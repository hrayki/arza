import { useNavigate, useParams } from "@tanstack/react-router"
import { useEffect } from "react"
import { useOpenEntity } from "@/lib/open-entity"

export function OpenPage() {
  const { id } = useParams({ from: "/app/open/$id" })
  const openEntity = useOpenEntity()
  const navigate = useNavigate()
  useEffect(() => {
    void openEntity(id, { replace: true }).then((opened) => {
      if (!opened) void navigate({ to: "/", replace: true })
    })
  }, [id, openEntity, navigate])
  return null
}
