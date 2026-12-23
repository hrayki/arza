import { type ChangeSet, ChangeSet as Changes, Text } from "@codemirror/state"
import { difference } from "@/features/editor/open-editor"

type Unheard = { seq: number; changes: ChangeSet; before: Text }

export type Told = { seq: number; revision: number }

export class Agreed {
  private seq = 0
  private unheard: Unheard[] = []
  private titleTold = 0

  constructor(private revision: number) {}

  typed(changes: ChangeSet, before: Text): Told {
    this.unheard.push({ seq: ++this.seq, changes, before })
    return { seq: this.seq, revision: this.revision }
  }

  titled(): Told {
    this.titleTold = ++this.seq
    return { seq: this.seq, revision: this.revision }
  }

  heard(seq: number) {
    this.unheard = this.unheard.filter((u) => u.seq > seq)
  }

  replaced(words: string, revision: number, after: number, shown: Text): { changes: ChangeSet; again?: Told; title: "theirs" | Told } {
    this.heard(after)
    this.revision = revision
    const before = this.unheard[0]?.before ?? shown
    const theirs = Changes.of(difference(before.toString(), words), before.length)
    const mine = this.unheard.reduce<ChangeSet | undefined>((all, u) => all?.compose(u.changes) ?? u.changes, undefined)
    const title = this.titleTold > after ? this.titled() : "theirs"
    if (!mine) return { changes: theirs, title }
    this.unheard = []
    const again = this.typed(mine.map(theirs), Text.of(words.split("\n")))
    return { changes: theirs.map(mine, true), again, title }
  }
}
