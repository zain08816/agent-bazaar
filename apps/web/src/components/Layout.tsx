import { NavLink, Outlet } from "react-router-dom";
import { ServerBanner } from "./ServerBanner";

const nav = [
  { to: "/", label: "Overview", end: true },
  { to: "/demo", label: "Live Demo" },
  { to: "/docs", label: "Docs" },
  { to: "/api", label: "API Reference" },
];

export function Layout() {
  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-40 border-b border-hairline bg-surface/90 backdrop-blur-sm">
        <div className="mx-auto flex max-w-6xl flex-col gap-2 px-4 py-2.5 sm:px-6 md:flex-row md:items-center md:justify-between md:gap-4">
          <NavLink to="/" className="flex shrink-0 items-center gap-2.5 text-ink no-underline">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-[5px] bg-ink text-[11px] font-semibold tracking-wide text-canvas">
              AP
            </span>
            <span className="whitespace-nowrap text-[15px] font-semibold tracking-tight">
              Agent Pay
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
                    "shrink-0 whitespace-nowrap rounded-[5px] px-2.5 py-1.5 text-[12px] font-medium no-underline transition-colors sm:px-3 sm:text-[13px]",
                    isActive
                      ? "bg-ink text-canvas"
                      : "text-muted hover:bg-canvas hover:text-ink",
                  ].join(" ")
                }
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </div>
      </header>
      <ServerBanner />
      <Outlet />
      <footer className="border-t border-hairline bg-surface">
        <div className="mx-auto flex max-w-6xl flex-col gap-2 px-4 py-8 text-[13px] text-muted sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <p>Simulated payments only — no real money or card networks.</p>
          <p className="font-mono text-[12px]">Apache-2.0 · github.com/zain08816/agent-bazaar</p>
        </div>
      </footer>
    </div>
  );
}
