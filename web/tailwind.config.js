const c = (name) => `rgb(var(--${name}) / <alpha-value>)`;
/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  safelist: ['btn-primary', 'btn-soft', 'btn-ghost', 'btn-danger'],
  theme: {
    extend: {
      colors: {
        ground: c('ground'), surface: c('surface'), surface2: c('surface2'), line: c('line'),
        fg: c('fg'), muted: c('muted'), accent: c('accent'), 'accent-ink': c('accent-ink'),
        'accent-soft': c('accent-soft'), 'accent-text': c('accent-text'), online: c('online'),
        danger: c('danger'), 'danger-soft': c('danger-soft'),
      },
      fontFamily: { sans: ['"Inter Variable"', 'system-ui', '"Noto Sans Bengali"', '"Hind Siliguri"', 'sans-serif'] },
      transitionTimingFunction: { soft: 'cubic-bezier(0.05, 0.7, 0.1, 1)', std: 'cubic-bezier(0.2, 0, 0, 1)' },
    },
  },
  plugins: [],
};
