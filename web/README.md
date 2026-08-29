# Onsite web

The Onsite frontend is a Vite + React + TypeScript application using Tailwind CSS 4 and shadcn/ui.

## Development

```sh
yarn install
yarn dev
```

## Checks

```sh
yarn lint
yarn format:check
yarn test
yarn build
yarn e2e
```

## UI components

shadcn/ui components are generated into `src/components/ui` and owned by this repository. Add new components from the `web` directory with:

```sh
yarn dlx shadcn@latest add <component>
```

The component configuration lives in `components.json`, and shared class-name merging is provided by `src/lib/utils.ts`.
