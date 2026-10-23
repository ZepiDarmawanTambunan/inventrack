// Akar situs: arahkan ke dashboard (penjaga login ada di AppShell & halaman login).
import { redirect } from "next/navigation";

export default function Home() {
  redirect("/dashboard");
}
