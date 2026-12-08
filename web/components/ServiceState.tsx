import Link from "next/link";
import { CircleHelp } from "lucide-react";
export function ServiceState({
  title = "The directory is temporarily unavailable",
  message = "Please try this page again shortly.",
  href,
  label,
}: {
  title?: string;
  message?: string;
  href?: string;
  label?: string;
}) {
  return (
    <div className="emptyState" role="status">
      <CircleHelp size={25} />
      <h3>{title}</h3>
      <p>{message}</p>
      {href && (
        <Link className="arrowLink" href={href}>
          {label}
        </Link>
      )}
    </div>
  );
}
