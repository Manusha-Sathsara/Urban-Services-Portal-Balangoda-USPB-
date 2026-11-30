This is a [Next.js](https://nextjs.org) project bootstrapped with [`create-next-app`](https://nextjs.org/docs/app/api-reference/cli/create-next-app).

## Getting Started

First, run the development server:

```bash
npm run dev
# or
yarn dev
# or
pnpm dev
# or
bun dev
```

Open [http://localhost:3000](http://localhost:3000) with your browser to see the result.

You can start editing the page by modifying `app/page.tsx`. The page auto-updates as you edit the file.

This project uses [`next/font`](https://nextjs.org/docs/app/building-your-application/optimizing/fonts) to automatically optimize and load [Geist](https://vercel.com/font), a new font family for Vercel.

## Learn More

To learn more about Next.js, take a look at the following resources:

- [Next.js Documentation](https://nextjs.org/docs) - learn about Next.js features and API.
- [Learn Next.js](https://nextjs.org/learn) - an interactive Next.js tutorial.

You can check out [the Next.js GitHub repository](https://github.com/vercel/next.js) - your feedback and contributions are welcome!

## Deploy on Vercel

The easiest way to deploy your Next.js app is to use the [Vercel Platform](https://vercel.com/new?utm_medium=default-template&filter=next.js&utm_source=create-next-app&utm_campaign=create-next-app-readme) from the creators of Next.js.

Check out our [Next.js deployment documentation](https://nextjs.org/docs/app/building-your-application/deploying) for more details.




## 🌳 Environmental Certificate Module 

The Environmental Certificate Management module allows Public Health Inspectors (PHI) to review, approve, and print official clearances for municipal businesses. This full-stack workflow bridges the Go API and the Next.js portal.

### 📌 Key Features
* **Status Management:** Seamless `PATCH` updates to transition certificate states (`PENDING`, `APPROVED`, `REJECTED`).
* **Dynamic UI Integration:** Integrated approval forms nested within the Admin Dashboard routing architecture.
* **Gazette Print Engine:** A strictly calibrated, UI-free printing canvas utilizing CSS `@media print` rules and absolute positioning for physical A4 government Gazette paper alignment.
* **Automated Quality Assurance:** Full End-to-End (E2E) UI testing using the Cypress framework.

### 🛠️ Architecture & Tech Stack
* **Frontend:** Next.js 16 (App Router), React, Tailwind CSS
* **Backend:** Go (Fiber framework), PostgreSQL
* **QA Automation:** Cypress E2E

### 🔌 API Integration
* `PATCH /api/v1/environmental-certs/:id/status`
  * Payload: `{ status: string, inspection_notes: string }`
  * Configured with explicit CORS headers to successfully bridge port 3100 (Client) and port 3000 (Server).
* `GET /api/v1/environmental-certs/approved`
  * Retrieves the filtered certificate queue specifically for the Print Engine.

### 📄 Frontend Route Structuregit add README.md
* `/admin-inspection`: The interactive inspection approval dashboard.
* `/print-engine`: The isolated, unstyled X/Y coordinate print canvas.

## Quality Assurance
This project uses Cypress for End-to-End (E2E) testing.
To run the automated UI tests locally:
1. Ensure the Next.js frontend (port 3100) and Go backend (port 3000) are running.
2. Open a new terminal and run: `npx cypress open`
3. Select **E2E Testing** -> **Chrome** -> `inspection.cy.ts`.