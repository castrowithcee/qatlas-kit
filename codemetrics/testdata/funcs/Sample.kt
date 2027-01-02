package shop

class Cart(val items: List<Int>) {
    // } comment
    fun total(): Int {
        var n = 0
        for (i in items) {
            if (i > 1 && i < 9 || i == 0) {
                n += i
            }
        }
        val label = when (n) {
            1 -> "{"
            2, 3 -> "two"
            else -> "many"
        }
        items.forEach { x -> if (x > 0) println(x) }
        return n
    }

    companion object {
        fun make(): Cart { return Cart(listOf()) }
    }
}

fun String.shout(): String = this.uppercase()

fun <T> first(xs: List<T>): T? {
    while (xs.isEmpty()) {
        break
    }
    return xs.firstOrNull()
}
