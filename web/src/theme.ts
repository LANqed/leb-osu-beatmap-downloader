import { createTheme } from '@mui/material/styles'

// Strict Material Design 2 theme: 4dp corners, Indigo/Pink palette, standard elevation shadows.
export const md2Theme = createTheme({
  palette: {
    mode: 'light',
    primary: {
      main: '#3f51b5',
      light: '#757de8',
      dark: '#002984',
    },
    secondary: {
      main: '#e91e63',
      light: '#ff6090',
      dark: '#b0003a',
    },
    background: {
      default: '#f5f5f5',
      paper: '#ffffff',
    },
  },
  shape: {
    borderRadius: 4,
  },
  typography: {
    fontFamily: '"Roboto", "Noto Sans SC", "Microsoft YaHei", sans-serif',
    h6: {
      fontWeight: 500,
      letterSpacing: '0.0075em',
    },
  },
  components: {
    MuiAppBar: {
      defaultProps: {
        elevation: 4,
      },
    },
    MuiCard: {
      defaultProps: {
        elevation: 2,
      },
    },
    MuiTextField: {
      defaultProps: {
        variant: 'outlined',
        size: 'small',
      },
    },
    MuiButton: {
      styleOverrides: {
        root: {
          borderRadius: 0,
          fontWeight: 500,
        },
      },
    },
    MuiIconButton: {
      styleOverrides: {
        root: {
          borderRadius: 0,
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          fontWeight: 500,
        },
      },
    },
  },
})
