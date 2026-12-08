import type { Metadata } from "next";
import "@fontsource-variable/dm-sans";
import "@fontsource-variable/manrope";
import "maplibre-gl/dist/maplibre-gl.css";
import "./globals.css";
import { Brand } from "@/components/Brand";
import { Nav } from "@/components/Nav";
import { MapsProvider } from "@/components/MapsBrowserKey";
import Link from "next/link";
export const metadata: Metadata = {
  metadataBase: new URL(process.env.PUBLIC_ORIGIN || "http://localhost:3000"),
  applicationName: "RentSay",
  openGraph: {type:"website",siteName:"RentSay",title:"RentSay",description:"Landlord reviews and sourced rental property records.",images:[{url:"/brand/rentsay-social.png",width:1200,height:630,alt:"RentSay — tenant reviews and rental records"}]},
  twitter: {card:"summary_large_image",title:"RentSay",images:["/brand/rentsay-social.png"]},
  icons: {apple:"/brand/rentsay-touch.png"},
  title: {
    default: "RentSay | Tenant reviews and rental records",
    template: "%s | RentSay",
  },
  description:
    "Search documented landlord and property management profiles, explore rental portfolios, and share your experience as a tenant.",
};
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <a href="#main" className="skipLink">
          Skip to content
        </a>
        <Nav />
        <main id="main">
          <MapsProvider browserKey={process.env.MAPS_EMBED_BROWSER_KEY || ""}>{children}</MapsProvider>
        </main>
        <footer>
          <div className="frame footerInner">
            <Brand />
            <div>
              <Link href="/discover">Directory</Link>
              <Link href="/properties">Property records</Link>
              <Link href="/coverage">Data coverage</Link>
              <Link href="/contribute">Add a landlord or property</Link>
              <Link href="/privacy">Reviews and privacy</Link>
              <Link href="/terms">Terms of use</Link>
              <Link href="/advertise">Advertise with RentSay</Link>
            </div>
          </div>
        </footer>
      </body>
    </html>
  );
}
