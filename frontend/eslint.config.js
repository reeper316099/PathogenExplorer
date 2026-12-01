// ESLint flat config: typescript-eslint strict + type-aware rules. Generated Wails bindings are
// excluded (they are machine-written and validated at runtime with zod instead).
import js from "@eslint/js";
import tseslint from "typescript-eslint";
import globals from "globals";

export default tseslint.config(
  { ignores: ["dist/", "bindings/", "node_modules/", "eslint.config.js"] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  {
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        projectService: {
          allowDefaultProject: ["vite.config.ts", "playwright.config.ts", "e2e/*.ts"],
          defaultProject: "tsconfig.node.json",
        },
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      "@typescript-eslint/no-explicit-any": "error",
      "@typescript-eslint/no-non-null-assertion": "error",
      "@typescript-eslint/explicit-function-return-type": ["error", { allowExpressions: true }],
      "no-restricted-properties": [
        "error",
        { object: "element", property: "innerHTML", message: "Build DOM with createElement/textContent." },
      ],
      "no-restricted-syntax": [
        "error",
        {
          selector: "MemberExpression[property.name='innerHTML']",
          message: "innerHTML is banned; use textContent.",
        },
        { selector: "MemberExpression[property.name='outerHTML']", message: "outerHTML is banned." },
        {
          selector: "CallExpression[callee.property.name='insertAdjacentHTML']",
          message: "insertAdjacentHTML is banned.",
        },
      ],
    },
  },
);
