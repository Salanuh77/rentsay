import Link from "next/link";
import { CircleHelp } from "lucide-react";
export function ServiceState({
  title = "The directory is temporarily unavailable",
  message = "Please try this page again shortly.",
  href,
  label,
  pageHeading = false,
}: {
  title?: string;
  message?: string;
  href?: string;
  label?: string;
  pageHeading?: boolean;
}) {
  const Heading = pageHeading ? "h1" : "h3";
  return (
    <div className="emptyState" role="status">
      <CircleHelp size={25} />
      <Heading>{title}</Heading>
      <p>{message}</p>
      {href && (
        <Link className="arrowLink" href={href}>
          {label}
        </Link>
      )}
    </div>
  );
}
