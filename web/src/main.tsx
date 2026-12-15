import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { CSPProvider } from '@base-ui/react/csp-provider';
import { MotionConfig } from 'motion/react';
import { App } from './App';
import { LanguageProvider } from './i18n';
import './app.css';
import './system.css';

// Strict CSP (style-src 'self'): Base UI must not inject <style> tags.
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <CSPProvider disableStyleElements>
      <LanguageProvider>
        <MotionConfig reducedMotion="user">
          <App />
        </MotionConfig>
      </LanguageProvider>
    </CSPProvider>
  </StrictMode>,
);
