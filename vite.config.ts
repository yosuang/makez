import { defineConfig } from "vite-plus";

export default defineConfig({
  defaultPackage: "./apps/web",
  fmt: {
    ignorePatterns: [
      "apps/web/src/routeTree.gen.ts",
      ".github/**",
      ".golangci.yml",
      ".mise.toml",
      "api/**",
      "build/**",
      "cmd/**",
      "deploy/**",
      "docs/**",
      "internal/**",
      "scripts/**",
      "sqlc.yaml",
      "*.md",
    ],
  },
  lint: {
    options: {
      typeAware: true,
      typeCheck: true,
    },
    ignorePatterns: ["apps/web/src/routeTree.gen.ts"],
  },
});
