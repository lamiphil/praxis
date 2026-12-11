import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { CSPProvider } from '@base-ui/react/csp-provider';
import { MotionConfig } from 'motion/react';
import { App } from './App';
import './app.css';

// Strict CSP (style-src 'self'): Base UI must not inject <style> tags.
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <CSPProvider disableStyleElements>
      <MotionConfig reducedMotion="user">
        <App />
      </MotionConfig>
    </CSPProvider>
  </StrictMode>,
);
