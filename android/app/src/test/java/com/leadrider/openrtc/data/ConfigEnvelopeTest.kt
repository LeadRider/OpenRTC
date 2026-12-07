package com.leadrider.openrtc.data

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class ConfigEnvelopeTest {
    @Test
    fun roundTripPreservesIvAndCiphertext() {
        val iv = ByteArray(ConfigEnvelope.IV_BYTES) { it.toByte() }
        val ciphertext = ByteArray(48) { (it + 17).toByte() }

        val (decodedIv, decodedCiphertext) =
            ConfigEnvelope.decode(ConfigEnvelope.encode(iv, ciphertext))

        assertArrayEquals(iv, decodedIv)
        assertArrayEquals(ciphertext, decodedCiphertext)
    }

    @Test
    fun encodedValueIsBase64AndDoesNotContainPlaintext() {
        val encoded = ConfigEnvelope.encode(
            ByteArray(ConfigEnvelope.IV_BYTES) { 1 },
            "secret-tunnel-key".toByteArray(),
        )

        assertTrue(encoded.matches(Regex("[A-Za-z0-9+/]+={0,2}")))
        assertTrue(!encoded.contains("secret-tunnel-key"))
    }

    @Test
    fun rejectsWrongIvLength() {
        assertThrows(IllegalArgumentException::class.java) {
            ConfigEnvelope.encode(
                ByteArray(ConfigEnvelope.IV_BYTES - 1),
                ByteArray(32) { 1 },
            )
        }
    }

    @Test
    fun rejectsCiphertextWithoutTag() {
        assertThrows(IllegalArgumentException::class.java) {
            ConfigEnvelope.encode(
                ByteArray(ConfigEnvelope.IV_BYTES),
                ByteArray(ConfigEnvelope.TAG_BITS / 8 - 1),
            )
        }
    }

    @Test
    fun rejectsMalformedEncodedValue() {
        assertThrows(IllegalArgumentException::class.java) {
            ConfigEnvelope.decode("not base64!!")
        }
    }

    @Test
    fun rejectsTruncatedPayload() {
        val tooShort = java.util.Base64.getEncoder()
            .encodeToString(ByteArray(ConfigEnvelope.IV_BYTES + 4))

        assertThrows(IllegalArgumentException::class.java) {
            ConfigEnvelope.decode(tooShort)
        }
    }
}
