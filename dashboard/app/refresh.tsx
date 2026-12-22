"use client";
import { useRouter } from "next/navigation";
import { useEffect } from "react";

/** Reloads the book every few seconds, so entries appear while a call is going on. */
export function Refresh() {
  const router = useRouter();
  useEffect(() => {
    const id = setInterval(() => {
      if (!document.hidden) router.refresh();
    }, 3000);
    return () => clearInterval(id);
  }, [router]);
  return null;
}
