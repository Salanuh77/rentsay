import { SponsorshipInquiry } from "@/components/SponsorshipInquiry";

export const metadata = { title: "Advertise with RentSay" };
export default function Advertise() {
  return (
    <div className="narrow contentPage">
      <span className="eyebrow">
        <i className="stroke" />
        Local businesses
      </span>
      <h1>Advertise with RentSay</h1>
      <p className="lead">
        Ask about a sponsored placement in a city you serve. Tell our team where
        you would like your business to appear.
      </p>
      <SponsorshipInquiry />
    </div>
  );
}
