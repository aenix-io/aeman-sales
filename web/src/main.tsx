import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { SalesApp } from "./SalesApp";

const container = document.getElementById("root");
if (!container) {
  throw new Error("missing #root element");
}

createRoot(container).render(
  <StrictMode>
    <SalesApp />
  </StrictMode>,
);
