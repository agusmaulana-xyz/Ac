import type { Metadata, Viewport } from "next";
import { Inter, Plus_Jakarta_Sans } from "next/font/google";
import Script from "next/script";
import { InitialApiLoading } from "./components/InitialApiLoading";
import "./globals.css";

const inter = Inter({
  subsets: ["latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-inter",
  display: "swap",
});

const plusJakarta = Plus_Jakarta_Sans({
  subsets: ["latin"],
  weight: ["600", "700", "800"],
  variable: "--font-jakarta",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Algentra Capital | AI Copy Trading",
  description:
    "Algentra Capital menghadirkan sinyal XAUUSD berbasis AI yang dieksekusi otomatis melalui EA MetaTrader dan disalin ke akun Copy Trading.",
  icons: {
    icon: [
      { url: "/brand-kit/favicon/favicon-16.png", sizes: "16x16", type: "image/png" },
      { url: "/brand-kit/favicon/favicon-32.png", sizes: "32x32", type: "image/png" },
      { url: "/brand-kit/favicon/favicon-48.png", sizes: "48x48", type: "image/png" },
      { url: "/brand-kit/favicon/favicon-192.png", sizes: "192x192", type: "image/png" },
      { url: "/brand-kit/favicon/favicon-512.png", sizes: "512x512", type: "image/png" },
    ],
    apple: [{ url: "/brand-kit/favicon/favicon-180.png", sizes: "180x180", type: "image/png" }],
    other: [
      { rel: "icon", url: "/brand-kit/favicon/app-icon-maskable-512.png" },
    ],
  },
};

export const viewport: Viewport = {
  themeColor: "#09131c",
};

// Mirror base.html: theme read from cookie/localStorage, fallback dark, applied
// before paint to avoid a flash of the wrong theme.
const themeInitScript = `(function () {
  try {
    var cookieTheme = (document.cookie.match(/(?:^|;)\\s*theme=(dark|light)/) || [])[1];
    var stored = null;
    try { stored = localStorage.getItem("theme"); } catch (e) { /* cookie keeps the preference */ }
    var selected = stored === "dark" || stored === "light" ? stored : (cookieTheme === "light" ? "light" : "dark");
    document.documentElement.setAttribute("data-theme", selected);
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute("content", selected === "light" ? "#f3f6f9" : "#09131c");
  } catch (e) { /* keep server-rendered default */ }
})();`;

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html
      lang="id"
      data-theme="dark"
      className={`${inter.variable} ${plusJakarta.variable}`}
      suppressHydrationWarning
    >
      <body>
        <InitialApiLoading />
        <Script
          id="theme-init"
          strategy="beforeInteractive"
          dangerouslySetInnerHTML={{ __html: themeInitScript }}
        />
        {children}
      </body>
    </html>
  );
}
