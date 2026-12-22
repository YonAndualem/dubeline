import { login } from "../actions";

export default async function Login({ searchParams }: { searchParams: Promise<{ wrong?: string }> }) {
  const { wrong } = await searchParams;
  return (
    <main className="cover">
      <form action={login}>
        <h1>Dube Line</h1>
        <label htmlFor="password">Password</label>
        <input id="password" name="password" type="password" autoComplete="current-password" required autoFocus
          aria-describedby={wrong ? "wrong" : undefined} />
        {wrong && <p id="wrong" role="alert">That password is not right. Try again.</p>}
        <button>Open the book</button>
      </form>
    </main>
  );
}
