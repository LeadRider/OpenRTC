package com.leadrider.openrtc.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class AppConfigTest {
    private val key = "00".repeat(32)

    @Test
    fun validConfigurationPasses() {
        val config = AppConfig(
            provider = "jitsi",
            transport = "vp8channel",
            endpoint = "https://example.test/room",
            keyHex = key,
        )
        assertNull(config.validate())
    }

    @Test
    fun keyMustBe32Bytes() {
        val config = AppConfig(
            provider = "jitsi",
            transport = "vp8channel",
            endpoint = "room",
            keyHex = "abcd",
        )
        assertNotNull(config.validate())
    }

    @Test
    fun providerNoneDoesNotNeedARoom() {
        val config = AppConfig(
            provider = "none",
            transport = "datachannel",
            keyHex = key,
            engineName = "livekit",
            engineUrl = "wss://engine.example.test",
        )
        assertNull(config.validate())
    }

    @Test
    fun zeroSocksPortMeansAutomatic() {
        val config = AppConfig(
            provider = "jitsi",
            transport = "vp8channel",
            endpoint = "room",
            keyHex = key,
            socksPort = 0,
        )
        assertNull(config.validate())
    }

    @Test
    fun dnsHostStripsPortAndBrackets() {
        assertEquals("1.1.1.1", AppConfig(dns = "1.1.1.1:53").dnsHost())
        assertEquals("2606:4700:4700::1111", AppConfig(dns = "[2606:4700:4700::1111]:53").dnsHost())
        assertEquals("8.8.8.8", AppConfig(dns = "8.8.8.8").dnsHost())
    }

    @Test
    fun jsonRoundTripKeepsFields() {
        val config = AppConfig(
            provider = "telemost",
            transport = "seichannel",
            endpoint = "room",
            keyHex = key,
            dns = "9.9.9.9:53",
            socksPort = 1081,
            reconnect = false,
            timeoutMs = 12_000,
            mtu = 1400,
        )
        val restored = AppConfig.fromJson(config.toJson())
        assertEquals(config, restored)
    }
}
