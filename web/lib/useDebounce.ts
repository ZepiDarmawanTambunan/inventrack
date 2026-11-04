// useDebounce — menunda nilai hingga berhenti berubah selama
// `tunggu` milidetik (ronde UX 2026-11-04).
//
// Bukti kebutuhan: kotak pencarian Inventaris sebelumnya memicu
// satu request /items PER KETIKAN (terukur 18 request untuk 9
// huruf pada stack uji) karena efek muat bergantung langsung pada
// teks. Dengan debounce 300 ms, satu rangkaian ketikan menjadi
// satu request — hasil akhir yang dilihat pengguna sama, server
// & jaringan jauh lebih ringan.
import { useEffect, useState } from "react";

export function useDebounce<T>(nilai: T, tunggu = 300): T {
  const [stabil, setStabil] = useState(nilai);
  useEffect(() => {
    const t = setTimeout(() => setStabil(nilai), tunggu);
    return () => clearTimeout(t);
  }, [nilai, tunggu]);
  return stabil;
}
