import { redirect } from "@tanstack/react-router";
import type { RouterContext } from "#/routes/__root";
import { fetchAuthMe } from "./api/use-auth-me";

export async function requireAuth({ context }: { context: RouterContext }) {
  const session = await fetchAuthMe(context.queryClient, context.transport);
  if (!session) {
    throw redirect({ to: "/login" });
  }
  return { session };
}

export async function redirectIfAuthed({ context }: { context: RouterContext }) {
  const session = await fetchAuthMe(context.queryClient, context.transport);
  if (session) {
    throw redirect({ to: "/" });
  }
}
