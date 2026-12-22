import "server-only";
import { createHash, createHmac, timingSafeEqual } from "node:crypto";
import { cookies } from "next/headers";

const NAME = "dube_session";
const DAY = 24 * 60 * 60;

function password() {
  const p = process.env.DASHBOARD_PASSWORD ?? "";
  if (p.length < 12) throw new Error("DASHBOARD_PASSWORD must have at least 12 characters");
  return p;
}

function same(a: string, b: string) {
  const hash = (s: string) => createHash("sha256").update(s).digest();
  return timingSafeEqual(hash(a), hash(b));
}

// The password is the signing key, so changing it signs everyone out.
const sign = (expires: string) =>
  createHmac("sha256", password()).update("session:" + expires).digest("hex");

export async function signIn(attempt: string) {
  if (!same(attempt, password())) return false;
  const expires = String(Math.floor(Date.now() / 1000) + 7 * DAY);
  (await cookies()).set(NAME, `${expires}.${sign(expires)}`, {
    httpOnly: true,
    sameSite: "strict",
    secure: process.env.NODE_ENV === "production",
    maxAge: 7 * DAY,
    path: "/",
  });
  return true;
}

export async function signOut() {
  (await cookies()).delete(NAME);
}

export async function signedIn() {
  const [expires, signature] = ((await cookies()).get(NAME)?.value ?? "").split(".");
  if (!expires || !signature || !same(signature, sign(expires))) return false;
  return Number(expires) > Date.now() / 1000;
}
