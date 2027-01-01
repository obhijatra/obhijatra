// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package mail

import (
	"cmp"
	"context"
	"crypto/x509"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/obhijatra/obhijatra/server/internal/id"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
)

var (
	// ErrOff means that e-mail is not set up.
	ErrOff = errors.New("mail_off")
	// ErrNoAddress means that the server does not know the address at which people reach it, which a link needs.
	ErrNoAddress = errors.New("mail_no_address")
)

const (
	// soon is how long somebody waits at a page for one message.
	soon = 20 * time.Second
	// patient is how long one message from the queue may take. Some mail servers let strangers wait on purpose.
	patient = time.Minute
	// lasts is how long the server goes on with one message from the queue, all tries together.
	lasts = 10 * time.Minute
	// queued is how many messages wait at most in one queue. What is more is dropped, and the log says so: a mail
	// server that does not answer must not fill the memory.
	queued = 100
	// looked is for how many requests at most the server still looks whether there is anything to send. Strangers
	// make them, mostly for nothing, so they must not take the places of messages.
	looked = 1000
	// together is how many messages of one queue are sent at the same time.
	together = 4
)

// Service sends the messages of one server.
type Service struct {
	Site *site.Site
	// Roots are the authorities that may vouch for a mail server; nil means those that this computer trusts. Tests
	// put their own in its place.
	Roots *x509.CertPool
	// Again holds how long to wait before the second and the third try. Tests shorten it.
	Again []time.Duration

	ctx    context.Context
	cancel context.CancelFunc
	asked  queue // for links that somebody has asked for without signing in
	word   queue // for what is sent without being asked: nobody else can fill this one

	mu    sync.Mutex
	ended bool
	full  time.Time // when the log last said that a queue was full
	going sync.WaitGroup
	last  Last
}

// queue is where messages wait for which nobody does. Each channel holds something for each one that is there.
type queue struct {
	looks  chan struct{} // those that may turn out to be nothing
	places chan struct{} // messages
	lines  chan struct{} // those that are being sent
}

func newQueue() queue {
	return queue{make(chan struct{}, looked), make(chan struct{}, queued), make(chan struct{}, together)}
}

// How a message from a queue ended.
type How int

// Lost is for one that never went, and Perhaps for one where the line broke after it was handed over: it may have
// arrived, or not.
const (
	Gone How = iota
	Lost
	Perhaps
)

// Last is how the last messages went, as far as this run of the program knows. Nobody sees it otherwise when a
// message fails that no one waits for.
type Last struct {
	SentAt   int64
	FailedAt int64
	Failed   string // one of the codes
}

// New returns the service of a site. Nothing runs before there is something to send.
func New(s *site.Site) *Service {
	m := &Service{Site: s, Again: []time.Duration{2 * time.Minute, 6 * time.Minute}, asked: newQueue(), word: newQueue()}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	return m
}

// Stop gives up what is waiting and returns when nothing uses the site any more. The links in those messages are
// nowhere else, so they are lost; whoever wanted one asks again.
func (s *Service) Stop() {
	s.mu.Lock()
	s.ended = true
	s.mu.Unlock()
	s.cancel()
	s.going.Wait()
}

// Settings reads the settings as they are now.
func (s *Service) Settings(ctx context.Context) (n Settings, err error) {
	err = s.Site.DB.Read(ctx, func(t *store.Tx) error {
		n, err = Saved(t)
		return err
	})
	return n, err
}

// Ready returns an error if no link can be sent: ErrOff or ErrNoAddress.
func (s *Service) Ready(t *store.Tx) error {
	n, err := Saved(t)
	return cmp.Or(err, s.ready(n))
}

func (s *Service) ready(n Settings) error {
	switch {
	case !n.Set():
		return ErrOff
	case s.Site.Address() == "":
		return ErrNoAddress
	}
	return nil
}

// Last tells how the last messages went.
func (s *Service) Last() Last {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last
}

// Waiting is how many messages are on their way or wait for another try, and for how many requests the server still
// looks whether there is one.
func (s *Service) Waiting() (messages, looks int) {
	// In this order, for a look ends only after its message has a place.
	looks = len(s.asked.looks) + len(s.word.looks)
	return len(s.asked.places) + len(s.word.places), looks
}

// Send sends a letter at once, while somebody waits. It takes 20 seconds at most, and goes on when the person
// leaves, so that what the audit log says afterwards is true.
func (s *Service) Send(ctx context.Context, l Letter) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), soon)
	defer cancel()
	return s.send(ctx, l)
}

// Later sends the letter that make returns, and tries twice more if that does not work. It is for what somebody asks
// for who has not signed in. Nobody waits for it: also make runs later, so how long the caller takes says nothing
// about what make finds. It may return nil if there is nothing to send. Links in letters lie only in the memory
// until then, and never in the database.
func (s *Service) Later(make func(context.Context) (*Letter, error)) { s.join(&s.asked, make) }

// Tell is Later for what the server sends by itself to somebody who ought to know. However much strangers ask for,
// it does not wait behind that.
func (s *Service) Tell(make func(context.Context) (*Letter, error)) { s.join(&s.word, make) }

func (s *Service) join(q *queue, make func(context.Context) (*Letter, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return
	}
	select {
	case q.looks <- struct{}{}:
	default:
		s.tooMany()
		return
	}
	s.going.Go(func() {
		l, err := make(s.ctx)
		if err != nil && s.ctx.Err() == nil {
			s.Site.Log.Error("a message could not be written", "error", err)
		}
		if err != nil || l == nil {
			<-q.looks
			return
		}
		select {
		case q.places <- struct{}{}:
			<-q.looks
			defer func() { <-q.places }()
			s.end(*l, s.persist(q, *l))
		default:
			<-q.looks
			s.mu.Lock()
			s.tooMany()
			s.mu.Unlock()
			s.end(*l, Lost)
		}
	})
}

// tooMany notes that one was dropped, once a minute: whoever sends very many requests must not fill the log too.
func (s *Service) tooMany() {
	if now := time.Now(); s.full.IsZero() || now.Sub(s.full) >= time.Minute {
		s.full = now
		s.Site.Log.Warn("too many messages wait for the mail server, so at least one was not sent", "waiting", queued)
	}
}

// end tells whoever wrote the letter how it ended, unless the program stops.
func (s *Service) end(l Letter, how How) {
	if l.Done == nil || s.ctx.Err() != nil {
		return
	}
	if err := l.Done(s.ctx, how); err != nil && s.ctx.Err() == nil {
		s.Site.Log.Error("how a message ended could not be written down", "error", err)
	}
}

// errOver means that nobody would have any use of the letter now.
var errOver = errors.New("the link in the letter has ended")

// persist sends a letter in up to three tries.
func (s *Service) persist(q *queue, l Letter) How {
	ctx, cancel := context.WithTimeout(s.ctx, lasts)
	defer cancel()
	// Whenever it arrives, it is as old as this: of two in a mailbox the one that was asked for last is the newer.
	l.id, l.at = id.Random(), s.Site.Clock()
	how := Lost
	for try := 0; ; try++ {
		err := s.turn(ctx, q, l)
		if err == nil {
			return Gone
		}
		if s.ctx.Err() != nil || errors.Is(err, errOver) {
			return how
		}
		var f *Failure
		known := errors.As(err, &f)
		if known && f.Perhaps {
			how = Perhaps
		}
		if known && !f.Lasting && try < len(s.Again) {
			select {
			case <-time.After(s.Again[try]):
				continue
			case <-ctx.Done():
			}
		}
		if s.ctx.Err() == nil {
			s.Site.Log.Warn("a message was not sent", "about", l.About, "why", reason(err), "tries", try+1)
		}
		return how
	}
}

// turn waits for a free line and sends the letter once, if it is still of any use.
func (s *Service) turn(ctx context.Context, q *queue, l Letter) error {
	select {
	case q.lines <- struct{}{}:
	case <-ctx.Done():
		return &Failure{Why: ErrTimeout}
	}
	defer func() { <-q.lines }()
	ctx, cancel := context.WithTimeout(ctx, patient)
	defer cancel()
	if l.Works != nil {
		if works, err := l.Works(ctx); err != nil || !works {
			return cmp.Or(err, errOver)
		}
	}
	return s.send(ctx, l)
}

// reason is why, without the words of the mail server: they can name the person.
func reason(err error) string {
	var f *Failure
	if errors.As(err, &f) {
		return f.Why.Error()
	}
	return err.Error()
}

func (s *Service) send(ctx context.Context, l Letter) error {
	// Read for each try: in the meantime somebody may have put right what was wrong.
	n, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if err := s.ready(n); err != nil && (l.About != Trial || errors.Is(err, ErrOff)) {
		return err
	}
	if l.at.IsZero() {
		l.id, l.at = id.Random(), s.Site.Clock()
	}
	c := call{to: n, roots: s.Roots, hello: s.hello(), receiver: l.To}
	if n.Secret != nil {
		b, err := s.Site.Keys.DecryptSecret(secretAt(n.Host), n.Secret)
		if err != nil {
			return err
		}
		c.password = string(b)
	}
	organisation := cmp.Or(s.Site.Settings().Name, "Obhijatra")
	if c.content, err = l.write(n.From, cmp.Or(n.Name, organisation), organisation, s.Site.Address()); err != nil {
		return err
	}
	err = c.do(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.last.SentAt = s.Site.Clock.Ms()
	} else {
		s.last.FailedAt, s.last.Failed = s.Site.Clock.Ms(), reason(err)
	}
	return err
}

// hello is the name under which this server introduces itself: its own if it has one, for some mail servers
// turn away those without.
func (s *Service) hello() string {
	host := s.Site.Host()
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return "[IPv6:" + ip.String() + "]"
		}
		return "[" + ip.String() + "]"
	}
	return cmp.Or(host, "localhost")
}
