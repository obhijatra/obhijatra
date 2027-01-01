// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.objectweb.asm.ClassVisitor
import org.objectweb.asm.ConstantDynamic
import org.objectweb.asm.FieldVisitor
import org.objectweb.asm.Handle
import org.objectweb.asm.Label
import org.objectweb.asm.MethodVisitor
import org.objectweb.asm.Opcodes
import org.objectweb.asm.Type

/** The owners whose `load` and `loadLibrary` calls are found together with the name of the library. */
private val libraryLoaders = setOf("java/lang/System", "java/lang/Runtime")

/** A name in the form of source code, with nothing in it that could break the line of a report. */
internal fun dotted(internalName: String): String = printable(internalName.replace('/', '.'))

private fun printable(text: String): String = buildString {
    for (character in text) {
        if (character.isISOControl()) append("\\u%04x".format(character.code)) else append(character)
    }
}

/** The class and interface names inside a type: an array is reduced to its element; primitives give none. */
private fun objectNames(type: Type): List<String> = when (type.sort) {
    Type.METHOD -> (type.argumentTypes.toList() + type.returnType).flatMap(::objectNames)
    Type.ARRAY -> objectNames(type.elementType)
    Type.OBJECT -> listOf(type.internalName)
    else -> emptyList()
}

/**
 * Reads one compiled class: its superclass and interfaces, the types of fields, parameters, results and exceptions,
 * and in the code every type, field, call, constant (also a class, a method reference or a constant made at run time,
 * all the way down), array and caught exception. Not read: generic signatures, annotations and names of local
 * variables, which can call nothing.
 *
 * Each API is found once in a class, with the first line that uses it, if there is one.
 */
internal class ClassScanner(private val matchers: List<Matcher>) : ClassVisitor(Opcodes.ASM9) {
    private data class Key(val rule: ApiRule, val api: String, val isExtended: Boolean)

    private var className = "?"
    private var sourceFile: String? = null
    private val found = LinkedHashMap<Key, Int?>()

    fun findings(): List<Finding> = found.map { (key, line) ->
        Finding(key.rule, dotted(className), sourceFile?.let(::printable), line, key.api, key.isExtended)
    }

    override fun visit(
        version: Int,
        access: Int,
        name: String,
        signature: String?,
        superName: String?,
        interfaces: Array<out String>?
    ) {
        className = name
        superName?.let(::checkSupertype)
        interfaces?.forEach(::checkSupertype)
    }

    override fun visitSource(source: String?, debug: String?) {
        sourceFile = source
    }

    override fun visitField(
        access: Int,
        name: String,
        descriptor: String,
        signature: String?,
        value: Any?
    ): FieldVisitor? {
        checkDescriptor(descriptor, null)
        return null
    }

    override fun visitMethod(
        access: Int,
        name: String,
        descriptor: String,
        signature: String?,
        exceptions: Array<out String>?
    ): MethodVisitor {
        checkDescriptor(descriptor, null)
        exceptions?.forEach { checkType(it, null) }
        return Code()
    }

    private fun add(rule: ApiRule, api: String, line: Int?, isExtended: Boolean = false) {
        val key = Key(rule, api, isExtended)
        if (found[key] == null) found[key] = line
    }

    /** A superclass or interface: refused as a type, and as the owner of refused methods (see Matcher). */
    private fun checkSupertype(name: String) {
        checkType(name, null)
        matchers.filter { it.refusesSubclass(name) }.forEach { add(it.ban.rule, dotted(name), null, isExtended = true) }
    }

    /** An internal name, or an array descriptor (`[Ljava/net/Socket;`), as some instructions give. */
    private fun checkType(name: String, line: Int?) {
        for (target in objectNames(Type.getObjectType(name))) {
            matchers.filter { it.refusesType(target) }.forEach { add(it.ban.rule, dotted(target), line) }
        }
    }

    /** A field or method descriptor: every class it names. */
    private fun checkDescriptor(descriptor: String, line: Int?) {
        objectNames(Type.getType(descriptor)).forEach { checkType(it, line) }
    }

    /**
     * A call to [owner].[name], or a method reference to it. [pushed] is the text loaded by the instruction just before
     * the call, if there was one: only then is it sure which native library is meant. "(?)" says that it is not.
     */
    private fun checkCall(owner: String, name: String, descriptor: String, pushed: String?, line: Int?) {
        val target = objectNames(Type.getObjectType(owner)).singleOrNull() ?: return
        val library = when {
            target !in libraryLoaders -> ""
            name == "loadLibrary" -> "(${pushed?.let(::printable) ?: "?"})"
            name == "load" -> "(?)"
            else -> ""
        }
        matchers.filter { it.refusesCall(target, name, descriptor) }
            .forEach { add(it.ban.rule, "${dotted(target)}.$name$library", line) }
    }

    /** A method handle: its owner, the method it points at (field handles point at no method) and its descriptor. */
    private fun checkHandle(handle: Handle, line: Int?) {
        checkType(handle.owner, line)
        if (handle.tag >= Opcodes.H_INVOKEVIRTUAL) checkCall(handle.owner, handle.name, handle.desc, null, line)
        checkDescriptor(handle.desc, line)
    }

    /** A constant: a class literal or method type, a method handle, or a dynamic constant (read all the way down). */
    private fun checkConstant(value: Any?, line: Int?) {
        when (value) {
            is Type -> objectNames(value).forEach { checkType(it, line) }

            is Handle -> checkHandle(value, line)

            is ConstantDynamic -> {
                checkDescriptor(value.descriptor, line)
                checkHandle(value.bootstrapMethod, line)
                for (index in 0 until value.bootstrapMethodArgumentCount) {
                    checkConstant(value.getBootstrapMethodArgument(index), line)
                }
            }
        }
    }

    /**
     * One method's code. [pushed] holds a text only while the last instruction seen was the one that loaded it: every
     * other instruction clears it, and so does every label, because a jump may land there.
     */
    private inner class Code : MethodVisitor(Opcodes.ASM9) {
        private var line: Int? = null
        private var pushed: String? = null

        override fun visitLineNumber(line: Int, start: Label) {
            this.line = line
        }

        override fun visitLabel(label: Label) {
            pushed = null
        }

        override fun visitInsn(opcode: Int) {
            pushed = null
        }

        override fun visitIntInsn(opcode: Int, operand: Int) {
            pushed = null
        }

        override fun visitVarInsn(opcode: Int, varIndex: Int) {
            pushed = null
        }

        override fun visitTypeInsn(opcode: Int, type: String) {
            pushed = null
            checkType(type, line)
        }

        override fun visitFieldInsn(opcode: Int, owner: String, name: String, descriptor: String) {
            pushed = null
            checkType(owner, line)
            checkDescriptor(descriptor, line)
        }

        override fun visitMethodInsn(
            opcode: Int,
            owner: String,
            name: String,
            descriptor: String,
            isInterface: Boolean
        ) {
            val constant = pushed
            pushed = null
            checkType(owner, line)
            checkCall(owner, name, descriptor, constant, line)
            checkDescriptor(descriptor, line)
        }

        override fun visitInvokeDynamicInsn(
            name: String,
            descriptor: String,
            bootstrapMethodHandle: Handle,
            vararg bootstrapMethodArguments: Any?
        ) {
            pushed = null
            checkDescriptor(descriptor, line)
            checkHandle(bootstrapMethodHandle, line)
            bootstrapMethodArguments.forEach { checkConstant(it, line) }
        }

        override fun visitJumpInsn(opcode: Int, label: Label) {
            pushed = null
        }

        override fun visitLdcInsn(value: Any?) {
            pushed = value as? String
            checkConstant(value, line)
        }

        override fun visitIincInsn(varIndex: Int, increment: Int) {
            pushed = null
        }

        override fun visitTableSwitchInsn(min: Int, max: Int, dflt: Label, vararg labels: Label) {
            pushed = null
        }

        override fun visitLookupSwitchInsn(dflt: Label, keys: IntArray, labels: Array<out Label>) {
            pushed = null
        }

        override fun visitMultiANewArrayInsn(descriptor: String, numDimensions: Int) {
            pushed = null
            checkType(descriptor, line)
        }

        override fun visitTryCatchBlock(start: Label, end: Label, handler: Label, type: String?) {
            type?.let { checkType(it, line) }
        }
    }
}
