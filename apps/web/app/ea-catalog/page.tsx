import { SiteFrame } from "../components/SiteFrame";
import { EaCatalogPage } from "../components/EaCatalogPage";

export const metadata = {
  title: "Catalog Expert Advisor | Algentra Capital",
  description:
    "Jelajahi katalog Expert Advisor Algentra Capital lengkap dengan penjelasan strategi, profil risiko, dan hasil backtest historis.",
};

export default function CatalogPage() {
  return (
    <SiteFrame>
      <EaCatalogPage />
    </SiteFrame>
  );
}
