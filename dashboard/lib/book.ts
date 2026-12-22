import "server-only";

export type Balance = { customer: string; santim: number };
export type Entry = {
  id: number;
  customer: string;
  kind: "credit" | "payment";
  santim: number;
  item: string;
  quantity: number;
  unit: string;
  created: string;
  voided: boolean;
};
export type Book = { balances: Balance[]; entries: Entry[] };

/** Reads the book on the server, so the API token never reaches the browser. */
export async function readBook(): Promise<Book | null> {
  try {
    const res = await fetch(`${process.env.API_URL}/api/book`, {
      headers: {
        Authorization: `Bearer ${process.env.API_TOKEN}`,
        "X-Shop-Phone": process.env.SHOP_PHONE ?? "",
      },
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    });
    if (!res.ok) throw new Error(`server answered ${res.status}`);
    return await res.json();
  } catch (err) {
    console.error("could not read the book:", err);
    return null;
  }
}

/** Formats whole santim without going through a fraction. */
export function birr(santim: number) {
  const n = Math.abs(santim);
  const cents = n % 100;
  const whole = ((n - cents) / 100).toLocaleString("en-US");
  return cents ? `${whole}.${String(cents).padStart(2, "0")}` : whole;
}
