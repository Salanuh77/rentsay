import Link from "next/link";

export const metadata = { title: "Terms of use" };

export default function Terms() {
  return (
    <article className="frame contentPage">
      <h1>Terms of use</h1>
      <h2>Using rental records and reviews</h2>
      <p>RentSay connects tenant experiences with documented rental records. Sources and ownership can change. Follow a property's source link to check the date and the role it records. You can <Link href="/requests?kind=correction">request a correction</Link>.</p>
      <h2>Tenant property photos</h2>
      <p>Submit photos you took and have permission to share. By confirming the upload, you allow RentSay to display a processed copy with the rental after moderation. You can withdraw your photo from the property page. Keep people, private documents and identifying belongings out of the picture.</p>
      <h2>Maps and photography</h2>
      <p>When you use Google Maps features on RentSay, including Street View, you agree to the <a href="https://www.google.com/intl/en_US/help/terms_maps/">Google Maps and Google Earth Additional Terms of Service</a>. Google also explains how it uses information in its <a href="https://policies.google.com/privacy">Privacy Policy</a>.</p>
      <p>Building photographs carry their individual source and license. Keep the photographer credit and consult the linked license before reusing a photograph.</p>
      <Link href="/privacy">How RentSay handles reviews and privacy</Link>
    </article>
  );
}
