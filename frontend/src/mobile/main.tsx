import React from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource/inter/latin-400.css';
import '@fontsource/inter/latin-600.css';
import '@fontsource/inter/latin-700.css';
import '../typography.css';
import '../styles.css';
import '../theme.css';
import '../table-tools.css';
import '../confirm-dialog.css';
import './mobile.css';
import { MobileApp } from './MobileApp';
import { installRuntimeLogging } from '../lib/runtime-log';

installRuntimeLogging();

createRoot(document.getElementById('root')!).render(
	<React.StrictMode>
		<MobileApp />
	</React.StrictMode>,
);
