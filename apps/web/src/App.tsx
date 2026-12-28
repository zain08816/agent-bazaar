import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { Layout } from "./components/Layout";
import { ApiReference } from "./pages/ApiReference";
import { Demo } from "./pages/Demo";
import { Docs } from "./pages/Docs";
import { Manage } from "./pages/Manage";
import { Overview } from "./pages/Overview";

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route element={<Layout />}>
          <Route index element={<Overview />} />
          <Route path="demo" element={<Demo />} />
          <Route path="manage" element={<Manage />} />
          <Route path="manage/:section" element={<Manage />} />
          <Route path="docs/*" element={<Docs />} />
          <Route path="api" element={<ApiReference />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    </BrowserRouter>
  );
}
