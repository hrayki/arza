package app.arza.data

import java.security.SecureRandom
import java.util.UUID

private val random = SecureRandom()

fun newId(now: Long = System.currentTimeMillis()): String {
    val high = (now shl 16) or 0x7000L or random.nextInt(0x1000).toLong()
    val low = (random.nextLong() and 0x3FFFFFFFFFFFFFFFL) or Long.MIN_VALUE
    return UUID(high, low).toString()
}
