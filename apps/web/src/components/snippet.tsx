export function Snippet({ text }: { text: string }) {
  return text
    .replaceAll("**", "")
    .split(/[⟦⟧]/)
    .map((part, i) =>
      i % 2 ? (
        <strong key={i} className="font-semibold text-foreground">
          {part}
        </strong>
      ) : (
        part
      ),
    )
}
