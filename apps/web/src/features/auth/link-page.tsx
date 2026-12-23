import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import { footerLink } from "./auth-form"
import { AuthLayout } from "./auth-layout"

export function LinkPage({
  title,
  check,
  link,
  renew,
  children,
}: {
  title: string
  check: () => Promise<unknown>
  link: string[]
  renew: ReactNode
  children: ReactNode
}) {
  const { error, isSuccess } = useQuery({ queryKey: link, queryFn: async () => (await check()) ?? true, retry: false, staleTime: Infinity })
  const toSignIn = (
    <Link to="/login" className={footerLink}>
      Go to sign in
    </Link>
  )
  if (error)
    return (
      <AuthLayout title="This link doesn't work" footer={toSignIn}>
        <p className="text-center text-sm text-pretty text-muted-foreground">
          {error.message.replace(/\.$/, "")}. {renew}
        </p>
      </AuthLayout>
    )
  return (
    <AuthLayout title={title} footer={toSignIn}>
      {isSuccess && children}
    </AuthLayout>
  )
}
