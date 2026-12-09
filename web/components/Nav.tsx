"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Brand } from "./Brand";
export function Nav() {
  const path = usePathname();
  return (
    <header className="siteHeader">
      <div className="frame nav">
        <Brand />
        <nav aria-label="Main navigation">
          <Link
            aria-current={
              path === "/" || path === "/discover" ? "page" : undefined
            }
            href="/discover"
          >
            Discover
          </Link>
          <Link
            href="/properties"
            aria-current={path.startsWith("/properties") ? "page" : undefined}
          >
            Find a building
          </Link>
          <Link
            href="/rentals"
            aria-current={path.startsWith("/rentals") ? "page" : undefined}
          >
            Rentals
          </Link>
          <Link
            aria-current={path.startsWith("/coverage") ? "page" : undefined}
            href="/coverage"
          >
            Coverage
          </Link>
        </nav>
        <div className="navActions">
          <Link className="button dark writeBtn" href="/discover?review=1">
            Write a review
          </Link>
          <Link
            className="accountLink"
            href="/account"
            aria-label="Your account"
          >
            Account
          </Link>
        </div>
      </div>
    </header>
  );
}
