import Link from "next/link";

export const metadata = { title: "Reviews and privacy" };

export default function Privacy() {
  return <article className="frame contentPage">
    <h1>Reviews and privacy</h1>
    <h2>What readers see</h2>
    <p>Your public handle appears with your published review, ratings and whether you would rent from the landlord again. Choose a handle that you are comfortable sharing. Leave names of other tenants, unit numbers, phone numbers and private correspondence out of your review.</p>
    <h2>Account sign-in</h2>
    <p>When you verify an email address or use Google sign-in, RentSay keeps your email private. Your public alias identifies your contributions.</p>
    <h2>What staff review</h2>
    <p>Staff review submissions before publication. Your tenancy months help associate the review with the right landlord. Those dates stay private. Property ratings appear as category averages and counts on the property's page after publication.</p>
    <h2>Optional proof of tenancy</h2>
    <p>A redacted PDF can support a verification request. Remove signatures, account numbers, payments and unrelated household details. Only authorized staff can retrieve an uploaded document through the application. A decision removes staff access and schedules the original object for deletion. Backup snapshots may retain earlier copies until they expire.</p>
    <h2>Tenant property photos</h2>
    <p>You can choose to upload a photo you took of a rental. Staff check the caption and a processed image before publication. RentSay removes embedded camera and location metadata during processing and schedules the original file for deletion. You can remove your photo from the property page. Earlier backups may retain a copy until they expire.</p>
    <h2>Location and photography</h2>
    <p>Near me requests location from your browser after you select it. Nearby searches put rounded coordinates in the directory URL, which can appear in browser history or shared links. If you allow device location and the device cannot find a position, Near me tries a city estimate. You can also enter a ZIP code or choose “Use my approximate city.” RentSay estimates the city on its server from the connection’s internet address using a local DB-IP database. A mobile carrier or VPN can place this estimate in a different city.</p>
    <p>When a rental photo or street view comes into view, your browser requests it from the credited provider. Google may receive the public rental address or mapped coordinates, the RentSay site origin and your IP address. Nearby street imagery can show adjacent buildings and may predate a tenancy. See the <a href="https://policies.google.com/privacy">Google Privacy Policy</a>.</p>
    <h2>Sponsored placements</h2>
    <p>RentSay labels paid placements. Sponsors can pay for placement in a city or state. Tenant ratings and landlord search order are independent of payment. Staff receive the contact details you submit through the advertising form. RentSay counts outbound visits to sponsors in aggregate.</p>
    <h2>Sources and corrections</h2>
    <p>Public records and tenant submissions can describe different roles at the same address. Each profile shows the source and status of its relationships. You can submit a correction or dispute a review for staff to examine.</p>
    <p><Link href="/coverage">Explore data sources</Link> · <Link href="/requests?kind=correction">Request a correction</Link></p>
  </article>;
}
