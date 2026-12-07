// Institution details shown across the portal (masthead, footer, directory).
// Source: https://pust.ac.bd, read 2026-12-07.
// Only office contacts are listed; personal phones and addresses are left out.
// Update this file when an office holder changes.

export const UNIVERSITY = {
  name: 'Pabna University of Science and Technology',
  nameBn: 'পাবনা বিজ্ঞান ও প্রযুক্তি বিশ্ববিদ্যালয়',
  short: 'PUST',
  location: 'Rajapur, Pabna, Bangladesh',
  founded: 2008,
  phone: '+880 2588 842742',
  fax: '+880 2588 845173',
  email: 'registraroffice@pust.ac.bd',
  website: 'https://pust.ac.bd',
}

export const EXAM_OFFICE = {
  name: 'Office of the Controller of Examinations',
  nameBn: 'পরীক্ষা নিয়ন্ত্রণ বিভাগ',
  email: 'controller@pust.ac.bd',
  phone: '+880 2588 844965',
  url: 'https://pust.ac.bd/administration/Controller-Office',
  officers: [
    { name: 'Md. Moniruzzaman', title: 'Additional Controller of Examinations' },
    { name: 'Towhida Khanam', title: 'Additional Registrar' },
    { name: 'Siragul Islam', title: 'Assistant Exam Controller' },
    { name: 'Md. Zahidul Alam', title: 'Assistant Registrar' },
    { name: 'Md. Rakib Hosen Miazi', title: 'Section Officer' },
  ],
}

export const ADMINISTRATION = [
  { name: 'Prof. Dr. Abul Hasnat Md. Shamim', title: 'Vice-Chancellor', email: 'vc@pust.ac.bd', phone: '+880 2588 842379' },
  { name: 'Prof. Dr. Md. Nazrul Islam', title: 'Pro-Vice-Chancellor', email: 'provc@pust.ac.bd', phone: '+880 2588 844111' },
  { name: 'Prof. Dr. Md. Shamim Ahsan', title: 'Treasurer', email: 'treasurer@pust.ac.bd', phone: '+880 2588 844963' },
  { name: 'Bijon Kumar Brahma', title: 'Registrar', email: 'registrar@pust.ac.bd', phone: '+880 2588 845193' },
  { name: 'Dr. Md. Anwar Hossain', title: 'Dean, Faculty of Engineering and Technology', email: 'dean.et@pust.ac.bd' },
]

export const DEPARTMENT = {
  name: 'Department of Computer Science and Engineering',
  nameBn: 'কম্পিউটার সায়েন্স অ্যান্ড ইঞ্জিনিয়ারিং বিভাগ',
  short: 'CSE',
  faculty: 'Faculty of Engineering and Technology',
  email: 'cse@pust.ac.bd',
  phone: '+880 2588 844876',
  url: 'https://pust.ac.bd/academic/departments/dept_teachers/D01',
  chairman: 'Dr. Md. Abdur Rahim',
}

// CSE teachers, in the department's own order, from each teacher's profile page
// on pust.ac.bd (read 2026-12-07). onLeave: on study leave; the directory lists
// only teachers who are not on leave. Personal phones and emails are left out.
const PROFILE = 'https://pust.ac.bd/academic/departments/dept_teachers/dept_teachers_profile/'

export const CSE_FACULTY = [
  {
    name: 'Dr. Md. Abdur Rahim', title: 'Professor', email: 'rahim@pust.ac.bd', profile: PROFILE + '100009',
    roles: ['Chairman, Dept. of CSE (since Nov 2020)', 'Director, ICT Cell (since Nov 2022)'],
    education: [
      'Ph.D. in Computer Science and Engineering, The University of Aizu, Japan (2020)',
      'M.Sc. in CSE, University of Rajshahi (2009)',
      'B.Sc. (Hons.) in CSE, University of Rajshahi (2008)',
    ],
    research: ['Machine Learning', 'Computer Vision and Image Processing', 'Pattern Recognition', 'Human-Computer Interaction'],
  },
  {
    name: 'Md. Shafiul Azam', title: 'Associate Professor', email: 'msacse@pust.ac.bd', profile: PROFILE + '100003',
    education: ['M.Sc. in CSE, University of Rajshahi', 'B.Sc. (Hons.) in CSE, University of Rajshahi'],
    research: ['Machine Learning', 'Computer Vision and Image Processing', 'Pattern Recognition'],
  },
  {
    name: 'S. M. Hasan Sazzad Iqbal', title: 'Associate Professor', email: 'sazzad@pust.ac.bd', profile: PROFILE + '100002',
    education: [
      'M.Sc. in Information and Communication Engineering, University of Rajshahi',
      'B.Sc. (Hons.) in Information and Communication Engineering, University of Rajshahi',
    ],
    research: [],
  },
  {
    name: 'Dr. Md. Toukir Ahmed', title: 'Associate Professor', email: 'toukir@pust.ac.bd', profile: PROFILE + '100016',
    roles: ['Additional Director, Research and Technology Transfer Cell (RTTC)'],
    education: [
      'Ph.D. (Data Science & Engineering concentration), University of Illinois Urbana-Champaign, USA',
      'B.Sc. Engg. in CSE, BUET',
    ],
    research: ['Computer Vision', 'Artificial Intelligence', 'Machine Learning', 'Spectroscopy & Hyperspectral Imaging', 'Spectroscopic Software Design', 'Image Reconstruction', 'Remote Sensing', 'NLP & LLM', 'Bioinformatics'],
  },
  {
    name: 'Dr. Md. Khaled Ben Islam', title: 'Associate Professor', email: 'khaled@pust.ac.bd', profile: PROFILE + '100010',
    education: ['Ph.D., Griffith University, Australia', 'M.Sc. in CSE, RUET', 'B.Sc. in CSE, RUET'],
    research: ['IoT', 'Cyber Security', 'Artificial Intelligence', 'Environmental Monitoring', 'Bioinformatics'],
  },
  { name: 'Md. Mursalin', title: 'Assistant Professor', email: 'mursalin@pust.ac.bd', onLeave: true },
  { name: 'Md. Kislu Noman', title: 'Assistant Professor', email: 'noman@pust.ac.bd', onLeave: true },
  { name: 'Md. Mahmudul Hasan', title: 'Assistant Professor', email: 'mahmudul.cse@pust.ac.bd', onLeave: true },
  {
    name: 'Dr. Md. Niaz Imtiaz', title: 'Assistant Professor', email: 'niaz.cse@pust.ac.bd', profile: PROFILE + '100012',
    education: [
      'Ph.D. in Electrical and Computer Engineering, Toronto Metropolitan University, Canada',
      'M.Sc. Engg. in CSE, PUST',
      'B.Sc. Engg. in CSE, BUET',
    ],
    research: ['Generative AI', 'Computer Vision', 'Physiological Signal Processing', 'AI in Healthcare', 'Domain Adaptation', 'Explainable AI', 'Hyperspectral Imaging', 'Machine Learning', 'Natural Language Processing', 'Deep Learning', 'Time Series Data Analysis'],
  },
  {
    name: 'Nitun Kumar Podder', title: 'Assistant Professor', email: 'nitun@pust.ac.bd', profile: PROFILE + '100214',
    education: ['M.Sc. Engg. in CSE, KUET', 'B.Sc. Engg. in CSE, PUST'],
    research: ['Health Informatics', 'Deep Learning', 'Machine Learning', 'Computational Biology', 'Bioinformatics'],
  },
  {
    name: 'Nakib Aman', title: 'Assistant Professor', email: 'nakib.cse@pust.ac.bd', profile: PROFILE + '100228',
    education: ['Ph.D. in CSE, RUET (ongoing)', 'M.Sc. Engg. in CSE, RUET (2020)', 'B.Sc. Engg. in CSE, PUST (2015)'],
    research: ['Augmented Reality', 'Parallel Processing', 'Internet of Things (IoT)', 'Deep Learning', 'Machine Learning', 'Computer Vision', 'Biometrics'],
  },
]

export const CSE_STAFF = [
  { name: 'Md. Tipu Sultan', title: 'Senior Technical Officer' },
  { name: 'Md. Sazzadul Islam', title: 'Section Officer' },
  { name: 'Md. Gagiur Rahman', title: 'Technical Officer' },
  { name: 'Md. Ali Salman', title: 'Technical Officer' },
  { name: 'Asma Hoque', title: 'Section Officer G-2 (Academic)' },
]
