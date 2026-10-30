// Layout panel Master (SaaS Fase 3): semua halaman /platform/*
// dibungkus MasterShell — shell platform tersendiri, BUKAN
// AppShell tenant.
import MasterShell from "@/components/MasterShell";
import type { ReactNode } from "react";

export default function PlatformLayout({ children }: { children: ReactNode }) {
  return <MasterShell>{children}</MasterShell>;
}
