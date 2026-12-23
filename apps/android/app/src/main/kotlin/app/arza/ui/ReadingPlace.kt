package app.arza.ui

import app.arza.data.TitleStatus

private const val BEGUN = 3

class ReadingPlace(private val save: (readTo: Int, begins: Boolean) -> Unit) {
    private var at = 0
    private var moved = false
    private var wrote: Int? = null
    private var readTo = 0
    private var status: TitleStatus? = null

    private val over: Boolean
        get() = status == TitleStatus.Done || status == TitleStatus.Dropped

    fun known(readTo: Int, status: TitleStatus?): Int? {
        if (readTo == this.readTo && status == this.status) return null
        val elsewhere = readTo != this.readTo && readTo != wrote
        this.readTo = readTo
        this.status = status
        if (readTo != wrote || status != TitleStatus.InProgress) moved = false
        return readTo.takeIf { elsewhere && !over }
    }

    fun seen(percent: Int, byHand: Boolean) {
        at = percent
        if (byHand && !over) moved = true
    }

    fun keep() {
        val begins = status != TitleStatus.InProgress
        if (over || !moved || (begins && at < BEGUN)) return
        moved = false
        if (at == readTo) return
        wrote = at
        save(at, begins)
    }
}
