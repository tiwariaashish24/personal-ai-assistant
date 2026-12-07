import type { Metadata } from "next";
import "../styles.css";

export const metadata: Metadata = {
  title: "JARVIS Desktop Assistant",
  description: "A local-first desktop voice assistant",
};

const scriptPolicy = process.env.NODE_ENV === "production"
  ? "'self' 'unsafe-inline'"
  : "'self' 'unsafe-inline' 'unsafe-eval'";

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="en">
      <head>
        <meta
          httpEquiv="Content-Security-Policy"
          content={`default-src 'self'; script-src ${scriptPolicy}; style-src 'self' 'unsafe-inline'; connect-src 'self' https: http://127.0.0.1:7485 ws://127.0.0.1:3000; img-src 'self' data: blob:`}
        />
      </head>
      <body>{children}</body>
    </html>
  );
}
