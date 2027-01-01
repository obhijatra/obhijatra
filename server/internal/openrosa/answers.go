// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package openrosa

import (
	"encoding/xml"
	"errors"
	"net/http"
	"strconv"

	"github.com/obhijatra/obhijatra/server/internal/blob"
	"github.com/obhijatra/obhijatra/server/internal/site"
	"github.com/obhijatra/obhijatra/server/internal/store"
	"github.com/obhijatra/obhijatra/server/internal/xform"
)

// answer is an answer in words. The app shows them to whoever holds the phone, so they say what happened to a
// record and never quote it. They stand here and not in strings/, because no page of ours shows them. The
// Bangla is a draft until a named person has approved it.
type answer struct {
	status int
	en, bn string
	// wait is for 429 and 503: after how many seconds another try makes sense.
	wait int
}

func (a answer) Error() string { return a.en }

var (
	saidStored = answer{status: http.StatusCreated, en: "The record is stored.", bn: "রেকর্ডটি জমা হয়েছে।"}
	saidHeld   = answer{status: http.StatusCreated, en: "The record is stored. Somebody at the office has to look at it before it counts.",
		bn: "রেকর্ডটি জমা হয়েছে। হিসাবে ধরার আগে অফিসের কাউকে এটি দেখতে হবে।"}

	errOff = answer{status: http.StatusNotFound, en: "This server does not let other survey apps in. An administrator can switch that on.",
		bn: "এই সার্ভারে অন্য জরিপ অ্যাপ ব্যবহারের ব্যবস্থা চালু নেই। একজন অ্যাডমিন তা চালু করতে পারেন।"}
	errNothing = answer{status: http.StatusNotFound, en: "There is nothing here for this phone.", bn: "এখানে এই ফোনের জন্য কিছু নেই।"}

	errSignIn = answer{status: http.StatusUnauthorized, en: "Enter the user name and the password that the server made for this phone.",
		bn: "সার্ভার এই ফোনের জন্য যে ব্যবহারকারীর নাম ও পাসওয়ার্ড তৈরি করেছে, তা লিখুন।"}
	errWrong = answer{status: http.StatusUnauthorized, en: "The user name or the password is not right.", bn: "ব্যবহারকারীর নাম বা পাসওয়ার্ড ঠিক নয়।"}
	errEnded = answer{status: http.StatusUnauthorized, en: "The access of this phone has ended. Ask the office for a new one.",
		bn: "এই ফোনের প্রবেশাধিকার শেষ হয়ে গেছে। নতুন করে পেতে অফিসে জানান।"}
	errTries = answer{status: http.StatusTooManyRequests, en: "That was too many wrong tries. Wait a few minutes, then try again.",
		bn: "অনেকবার ভুল চেষ্টা হয়েছে। কয়েক মিনিট অপেক্ষা করে আবার চেষ্টা করুন।", wait: 300}

	errNoRecord = answer{status: http.StatusBadRequest, en: "This is not a record as survey apps send it. Nothing was stored.",
		bn: "জরিপ অ্যাপ যেভাবে রেকর্ড পাঠায়, এটি সেরকম নয়। কিছুই জমা হয়নি।"}
	errBroken = answer{status: http.StatusBadRequest, en: "The record did not arrive completely. Send it again.",
		bn: "রেকর্ডটি পুরোপুরি পৌঁছায়নি। আবার পাঠান।"}
	errStranger = answer{status: http.StatusBadRequest, en: "A file came along that no answer of the record names. Nothing was stored, so that the phone keeps everything.",
		bn: "এমন একটি ফাইল এসেছে, রেকর্ডের কোনো উত্তরে যার নাম নেই। ফোনে যেন সব থেকে যায়, তাই কিছুই জমা করা হয়নি।"}

	errMayNot = answer{status: http.StatusForbidden, en: "You may not send records for this form. Ask the office if you should. Nothing was stored.",
		bn: "আপনি এই ফর্মের রেকর্ড পাঠাতে পারেন না। পাঠানোর কথা থাকলে অফিসে জানান। কিছুই জমা হয়নি।"}
	errClosed = answer{status: http.StatusForbidden, en: "This form does not take records any more. Nothing was stored.",
		bn: "এই ফর্মে আর রেকর্ড নেওয়া হয় না। কিছুই জমা হয়নি।"}
	errSealed = answer{status: http.StatusForbidden, en: "The answers to this form have to be end-to-end encrypted, and only Obhijatra's own app can do that. Nothing was stored.",
		bn: "এই ফর্মের উত্তর এন্ড-টু-এন্ড এনক্রিপ্ট করতে হয়, যা শুধু অভিযাত্রার নিজের অ্যাপ পারে। কিছুই জমা হয়নি।"}
	errNoForm = answer{status: http.StatusNotFound, en: "This project has no form with this form ID and version. Nothing was stored.",
		bn: "এই প্রকল্পে এই ফর্ম আইডি ও সংস্করণের কোনো ফর্ম নেই। কিছুই জমা হয়নি।"}
	errOther = answer{status: http.StatusConflict, en: "A record with this ID is here already, with other answers or files, or from somebody else. Nothing was stored.",
		bn: "এই আইডির একটি রেকর্ড আগেই আছে, তবে অন্য উত্তর বা ফাইলসহ, কিংবা অন্য কারও পাঠানো। কিছুই জমা হয়নি।"}
	errTooLarge = answer{status: http.StatusRequestEntityTooLarge, en: "The record or one of its files is larger than this server accepts. Nothing was stored.",
		bn: "রেকর্ড বা এর কোনো ফাইল এত বড় যে এই সার্ভার তা নেয় না। কিছুই জমা হয়নি।"}
	errTooMany = answer{status: http.StatusRequestEntityTooLarge, en: "The record has more files than this server accepts. Nothing was stored.",
		bn: "রেকর্ডে এত বেশি ফাইল আছে যে এই সার্ভার তা নেয় না। কিছুই জমা হয়নি।"}
	errUnreadable = answer{status: http.StatusUnprocessableEntity, en: "The server cannot read this record. Nothing was stored.",
		bn: "সার্ভার এই রেকর্ড পড়তে পারে না। কিছুই জমা হয়নি।"}
	errNoID = answer{status: http.StatusUnprocessableEntity, en: "The record has no ID that the server can use, so it could not tell whether the record has come before. Nothing was stored.",
		bn: "রেকর্ডটির এমন কোনো আইডি নেই যা সার্ভার ব্যবহার করতে পারে, তাই এটি আগে এসেছে কি না বোঝা যায় না। কিছুই জমা হয়নি।"}

	errFull = answer{status: http.StatusServiceUnavailable, en: "The server has no room left for records. Keep them on the phone and try again later.",
		bn: "সার্ভারে রেকর্ড রাখার জায়গা শেষ। রেকর্ড ফোনে রেখে দিন, পরে আবার চেষ্টা করুন।", wait: 600}
	errBusy = answer{status: http.StatusServiceUnavailable, en: "The server is busy. Try again in a minute.",
		bn: "সার্ভার এখন ব্যস্ত। এক মিনিট পরে আবার চেষ্টা করুন।", wait: 30}
	errFault = answer{status: http.StatusInternalServerError, en: "Something went wrong on the server. Try again later.",
		bn: "সার্ভারে কোনো সমস্যা হয়েছে। পরে আবার চেষ্টা করুন।"}
)

// answerFor says what an app is told about an error.
func answerFor(err error) answer {
	var a answer
	var refused *xform.Refusal
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &a):
		return a
	case errors.Is(err, store.ErrNotFound):
		return errNothing
	case errors.Is(err, site.ErrFull):
		return errFull
	case errors.Is(err, store.ErrBusy):
		return errBusy
	case errors.Is(err, blob.ErrTooLarge), errors.As(err, &tooBig):
		return errTooLarge
	case errors.As(err, &refused) && refused.Code == "no_instance_id":
		return errNoID
	case errors.Is(err, xform.ErrRecord), errors.Is(err, store.ErrText), errors.Is(err, store.ErrIDLength):
		return errUnreadable
	}
	return errFault
}

// write sends the answer as the document that every OpenRosa app knows. Where the server's first language is
// Bangla it says everything in both languages: nobody knows which of them whoever holds the phone reads.
func (a answer) write(w http.ResponseWriter, bangla bool) {
	type message struct {
		Nature string `xml:"nature,attr"`
		Text   string `xml:",chardata"`
	}
	said := message{"submit_error", a.en}
	if a.status < 300 {
		said.Nature = "submit_success"
	}
	if bangla {
		said.Text = a.bn + " " + a.en
	}
	if a.wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(a.wait))
	}
	writeXML(w, a.status, struct {
		XMLName xml.Name `xml:"http://openrosa.org/http/response OpenRosaResponse"`
		Message message  `xml:"message"`
	}{Message: said})
}

// writeXML sends a document without any space between its elements: some of them are read by position.
func writeXML(w http.ResponseWriter, status int, v any) {
	b, err := xml.Marshal(v)
	if err != nil {
		panic(err) // all that is ever sent here are texts
	}
	b = append([]byte(`<?xml version="1.0" encoding="UTF-8"?>`), b...)
	for _, about := range []string{"Content-Disposition", "Accept-Ranges"} {
		w.Header().Del(about) // of the file that is not sent after all
	}
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	_, _ = w.Write(b) // an app that is gone by now asks again
}
