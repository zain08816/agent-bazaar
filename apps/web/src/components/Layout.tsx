import { NavLink, Outlet } from "react-router-dom";
import { ServerBanner } from "./ServerBanner";

const nav = [
  { to: "/", label: "Overview", end: true },
  { to: "/demo", label: "Live Demo" },
  { to: "/manage", label: "Manage" },
  { to: "/docs", label: "Docs" },
  { to: "/api", label: "API Reference" },
];

export function Layout() {
  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-40">
        <div className="awning relative h-3 awning-studs" aria-hidden />
        <div className="border-b border-bg2 bg-bg0/95 backdrop-blur-sm">
          <div className="mx-auto flex max-w-6xl flex-col gap-2 px-4 py-2.5 sm:px-6 md:flex-row md:items-center md:justify-between md:gap-4">
            <NavLink to="/" className="flex shrink-0 items-center gap-2.5 text-fg no-underline">
              <span className="inline-flex h-8 w-8 items-center justify-center rounded-[4px] border border-[#b57614] bg-gradient-to-b from-brass-bright to-brass text-[12px] font-bold tracking-wide text-bg0h shadow-[inset_0_1px_0_rgba(255,255,220,0.4),0_2px_4px_rgba(0,0,0,0.4)]">
                AB
              </span>
              <span className="font-display whitespace-nowrap text-[17px] font-semibold tracking-tight text-fg">
                Agent Bazaar
              </span>
            </NavLink>
            <nav className="flex items-center gap-1 overflow-x-auto pb-0.5 md:justify-end">
              {nav.map((item) => (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) =>
                    [
                      "shrink-0 whitespace-nowrap rounded-[4px] px-2.5 py-1.5 text-[12px] font-medium no-underline transition-colors sm:px-3 sm:text-[13px]",
                      isActive
                        ? "bg-gradient-to-b from-brass-bright to-brass text-bg0h shadow-[inset_0_1px_0_rgba(255,255,220,0.35),0_2px_0_#7c5c10]"
                        : "text-fg3 hover:bg-bg1 hover:text-fg",
                    ].join(" ")
                  }
                >
                  {item.label}
                </NavLink>
              ))}
            </nav>
          </div>
        </div>
      </header>
      <ServerBanner />
      <Outlet />
      <footer className="mt-8 border-t border-bg2 bg-bg0">
        <div className="mx-auto flex max-w-6xl flex-col gap-2 px-4 py-8 text-[13px] text-fg4 sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <p>Agent Bazaar — negotiation between buyer and merchant agents.</p>
          <p className="font-mono text-[12px] text-fg3">
            <a href="https://github.com/zain08816/agent-bazaar">GitHub</a>
            {" · "}
            <a href="https://github.com/zain08816/agent-bazaar/blob/main/LICENSE">Apache-2.0</a>
          </p>
        </div>
      </footer>
    </div>
  );
}
