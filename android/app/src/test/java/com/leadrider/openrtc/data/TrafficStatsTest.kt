package com.leadrider.openrtc.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TrafficStatsTest {
    @Test
    fun formatsBytesAndBinaryUnits() {
        assertEquals("0 B", formatTrafficBytes(0))
        assertEquals("1023 B", formatTrafficBytes(1023))
        assertEquals("1.0 KB", formatTrafficBytes(1024))
        assertEquals("1.5 KB", formatTrafficBytes(1536))
        assertEquals("1.0 MB", formatTrafficBytes(1024L * 1024))
        assertEquals("2.5 GB", formatTrafficBytes((2.5 * 1024 * 1024 * 1024).toLong()))
    }

    @Test
    fun clampsNegativeCounters() {
        assertEquals("0 B", formatTrafficBytes(-1))
    }

    @Test
    fun emptyStateOnlyForZeroCounters() {
        assertTrue(TrafficStats().isEmpty)
        assertTrue(!TrafficStats(uploadBytes = 1).isEmpty)
        assertTrue(!TrafficStats(downloadBytes = 1).isEmpty)
    }
}
