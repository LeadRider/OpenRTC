package com.leadrider.openrtc.data

import java.util.Base64

/**
 * Serializes the IV and ciphertext stored by [ConfigCrypto].
 *
 * Layout: `Base64(IV || ciphertext || GCM tag)`. The format is deliberately
 * independent of Android so it can be tested on the JVM.
 */
internal object ConfigEnvelope {
    const val IV_BYTES = 12
    const val TAG_BITS = 128

    private const val TAG_BYTES = TAG_BITS / 8

    fun encode(iv: ByteArray, ciphertext: ByteArray): String {
        require(iv.size == IV_BYTES) { "unexpected IV length ${iv.size}" }
        require(ciphertext.size >= TAG_BYTES) { "ciphertext is missing the GCM tag" }

        val payload = ByteArray(iv.size + ciphertext.size)
        iv.copyInto(payload)
        ciphertext.copyInto(payload, destinationOffset = iv.size)
        return Base64.getEncoder().encodeToString(payload)
    }

    fun decode(encoded: String): Pair<ByteArray, ByteArray> {
        val payload = Base64.getDecoder().decode(encoded)
        require(payload.size >= IV_BYTES + TAG_BYTES) {
            "encrypted value is missing the IV or GCM tag"
        }

        val iv = payload.copyOfRange(0, IV_BYTES)
        val ciphertext = payload.copyOfRange(IV_BYTES, payload.size)
        return iv to ciphertext
    }
}
