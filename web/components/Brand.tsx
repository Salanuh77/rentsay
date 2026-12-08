import Link from "next/link";
import { BuildingsMark } from "./BuildingsMark";
export function Brand() {
  return (
    <Link href="/" className="brand" aria-label="Landlord Atlas home">
      <BuildingsMark />
      <span>
        Landlord<span className="brandThin">Atlas</span>
      </span>
    </Link>
  );
}
