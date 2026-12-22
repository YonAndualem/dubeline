import { redirect } from "next/navigation";
import { birr, readBook, type Entry } from "../lib/book";
import { signedIn } from "../lib/session";
import { logout } from "./actions";
import { Refresh } from "./refresh";

export const dynamic = "force-dynamic";

const when = new Intl.DateTimeFormat("en-GB", {
  day: "numeric", month: "short", hour: "2-digit", minute: "2-digit", timeZone: "Africa/Addis_Ababa",
});

function what(e: Entry) {
  if (e.kind === "payment") return "Paid";
  const amount = e.quantity ? `${e.quantity} ${e.unit}`.trim() : "";
  if (!e.item) return amount || "Credit";
  return amount ? `${amount}${e.unit ? " of" : ""} ${e.item}` : e.item;
}

export default async function Page() {
  if (!(await signedIn())) redirect("/login");
  const book = await readBook();
  const owing = book?.balances.filter((b) => b.santim > 0) ?? [];
  const inCredit = book?.balances.filter((b) => b.santim < 0) ?? [];
  const total = owing.reduce((sum, b) => sum + b.santim, 0);

  return (
    <main className="page">
      <Refresh />
      <header>
        <h1>Dube Line</h1>
        <form action={logout}><button className="quiet">Sign out</button></form>
      </header>

      {!book ? (
        <p className="notice" role="alert">
          The book can&rsquo;t be reached right now. Nothing is lost. This page keeps trying.
        </p>
      ) : (
        <>
          <section className="total" aria-label="Total owed">
            <p className="sum">{birr(total)} <span>birr</span></p>
            <p>{owing.length === 0 ? "Nobody owes you anything" :
              `owed to you by ${owing.length} ${owing.length === 1 ? "person" : "people"}`}</p>
          </section>

          <div className="columns">
            <section>
              <h2>Who owes</h2>
              {owing.length === 0 && <p className="empty">Debts appear here when you add one by phone.</p>}
              <ul className="people">
                {owing.map((b) => (
                  <li key={b.customer}><span>{b.customer}</span><b>{birr(b.santim)}</b></li>
                ))}
              </ul>
              {inCredit.length > 0 && (
                <>
                  <h2>Paid ahead</h2>
                  <ul className="people">
                    {inCredit.map((b) => (
                      <li key={b.customer}><span>{b.customer}</span><b className="paid">{birr(b.santim)}</b></li>
                    ))}
                  </ul>
                </>
              )}
            </section>

            <section>
              <h2>Latest entries</h2>
              {book.entries.length === 0 ? (
                <p className="empty">Call and say: &ldquo;Abebe took 2 kilos of sugar for 240 birr.&rdquo;</p>
              ) : (
                <table>
                  <thead>
                    <tr><th>When</th><th>Who</th><th>What</th><th className="num">Birr</th></tr>
                  </thead>
                  <tbody>
                    {book.entries.map((e) => (
                      <tr key={e.id} className={e.voided ? "voided" : undefined}>
                        <td><time dateTime={e.created}>{when.format(new Date(e.created))}</time></td>
                        <td><span>{e.customer}</span></td>
                        <td><span>{what(e)}</span>{e.voided && <em>undone</em>}</td>
                        <td className={e.kind === "payment" ? "num paid" : "num"}>
                          <span>{e.kind === "payment" ? "−" : "+"}{birr(e.santim)}</span>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </section>
          </div>
        </>
      )}
    </main>
  );
}
