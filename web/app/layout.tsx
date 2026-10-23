import type { ReactNode } from "react";
import "./globals.css";

export const metadata = {
  title: "InvenTrack — Manajemen Inventaris",
  description: "Aplikasi manajemen inventaris perusahaan/instansi (Milestone 1).",
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="id">
      <body>{children}</body>
    </html>
  );
}
