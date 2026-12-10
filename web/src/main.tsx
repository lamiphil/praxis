import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { CSPProvider } from '@base-ui/react/csp-provider';
import { MotionConfig } from 'motion/react';
import { App } from './App';
import { navigate } from './router';
import './app.css';

if (location.pathname === '/app/' || location.pathname === '/app') navigate('/app/day', true);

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
