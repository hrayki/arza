package app.arza.ui

class Following(photo: String, page: Int) {
    var photo = photo
        private set

    private var page = page
    private var awaited = false

    fun settled(on: Int, there: String?, placeOf: (String) -> Int?): Int? {
        val turned = on != page || awaited
        page = on
        if (turned || there == photo) {
            awaited = there == null
            photo = there ?: photo
            return null
        }
        val moved = placeOf(photo)
        if (moved != null) return moved.also { page = it }
        awaited = there == null
        photo = there ?: photo
        return null
    }
}
