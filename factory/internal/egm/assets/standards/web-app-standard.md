# Web Application Standard

This standard defines the quality and implementation readiness bar for web frontend and user interface specifications.

## Core Principle

A frontend or web application specification passes if a competent engineer (or fresh AI session) can implement the user interface without guessing reactive state lifecycle, stylesheet tokens, accessibility invariants, or production bundle budgets.

## 1. Reactive State & Lifecycle

*   **Explicit State Primitives**: The design must define signals, stores, or state owners and avoid hidden global state.
*   **Leak Prevention**: Subscriptions, event listeners, intervals, and observers must define explicit cleanup handlers (`onCleanup`, `useEffect` return, etc.).
*   **Reactivity Boundary**: The spec must separate pure computed derivations (`createMemo`, `computed`) from side-effecting operations (`createEffect`, `watch`).

## 2. Layout, Styling & Design Tokens

*   **Theme & Contrast**: If dark/light themes are specified, color tokens must preserve WCAG AA contrast (minimum 4.5:1 for body text).
*   **Responsive Viewport**: Layouts must specify responsive behavior across mobile, tablet, and desktop breakpoints.
*   **CSS Isolation**: Scoped styling, CSS modules, or atomic utilities must be specified to prevent cascading global style collisions.

## 3. Bundle Budget & Production Build

*   **Production Build Verification**: The specification must declare the exact build command (e.g., `npm run build`, `vite build`) and verify `dist/` compilation.
*   **Dependency Sanity**: Third-party runtime dependencies must be explicitly justified; prefer platform DOM APIs and framework primitives.
*   **Asset Loading**: Large assets, fonts, and heavy libraries must use lazy loading or dynamic imports.

## 4. Accessibility & Semantic HTML

*   **Semantic Structure**: Use native HTML elements (`<header>`, `<main>`, `<button>`, `<nav>`) rather than `<div>` buttons.
*   **Keyboard & Focus**: Interactive components (tabs, modals, toggles) must declare keyboard navigation and visible focus rings.
*   **Screen Readers**: Dynamic UI states (expanded/collapsed, active tab) must declare appropriate ARIA attributes (`aria-selected`, `aria-expanded`).
