import { Link, Route, Routes } from "react-router-dom";
import { Home } from "./pages/Home.jsx";
import { Orders } from "./pages/Orders.jsx";
import { Settings } from "./pages/Settings.jsx";

/* global __FIXTURE_BUG__ */
const defaultBug = typeof __FIXTURE_BUG__ !== "undefined" && __FIXTURE_BUG__;

export function App({ bug = defaultBug }) {
  return (
    <>
      <nav aria-label="Main">
        <Link to="/">Home</Link> <Link to="/settings">Settings</Link> <Link to="/orders">Orders</Link>
      </nav>
      <main>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/settings" element={<Settings bug={bug} />} />
          <Route path="/orders" element={<Orders />} />
        </Routes>
      </main>
    </>
  );
}
