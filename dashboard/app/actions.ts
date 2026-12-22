"use server";
import { redirect } from "next/navigation";
import { signIn, signOut } from "../lib/session";

export async function login(form: FormData) {
  if (!(await signIn(String(form.get("password") ?? "")))) {
    await new Promise((r) => setTimeout(r, 1000)); // slows down guessing
    redirect("/login?wrong=1");
  }
  redirect("/");
}

export async function logout() {
  await signOut();
  redirect("/login");
}
