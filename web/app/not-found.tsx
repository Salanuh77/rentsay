import Link from "next/link";
export default function NotFound() {
  return (
    <div className="narrow contentPage">
      <span className="eyebrow">404</span>
      <h1>Page not found</h1>
      <p className="lead">This profile or page could not be located.</p>
      <Link className="button dark" href="/discover">
        Search the directory
      </Link>
    </div>
  );
}
