import type { Metadata } from "next";
import { SiteFrame } from "../components/SiteFrame";
import { EaLeaderboardPage } from "../components/EaLeaderboardPage";

export const metadata: Metadata = {
  title: "Leaderboard Expert Advisor | Algentra Capital",
  description:
    "Peringkat profit real-time akun Expert Advisor lengkap dengan saldo awal, equity, ROI, Max Drawdown (DD), dan winrate.",
};

export default function LeaderboardRoutePage() {
  return (
    <SiteFrame>
      <EaLeaderboardPage />
    </SiteFrame>
  );
}
